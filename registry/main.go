package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	_ "modernc.org/sqlite"
)

type config struct {
	listen       string
	data         string
	database     string
	origin       string
	trustedProxy netip.Addr
}

var nomadGateway = netip.MustParseAddr("172.18.0.1")

type mailSender func(context.Context, string, string) error

type registry struct {
	cfg  config
	host string
	db   *sql.DB
	keys *webauthn.WebAuthn
	mail mailSender
	now  func() time.Time
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func loadConfig() (config, error) {
	cfg := config{
		listen:   env("IVOIRE_LISTEN", "127.0.0.1:8744"),
		data:     env("IVOIRE_DATA", "data"),
		database: env("IVOIRE_DB", "songbook.db"),
		origin:   env("IVOIRE_ORIGIN", "https://songbook.froment.software"),
	}
	if value := os.Getenv("IVOIRE_TRUSTED_PROXY"); value != "" {
		ip, err := netip.ParseAddr(value)
		proxy := ip.Unmap()
		if err != nil || ip.Zone() != "" || (!proxy.IsLoopback() && proxy != nomadGateway) {
			return cfg, errors.New("IVOIRE_TRUSTED_PROXY must be a loopback IP or 172.18.0.1")
		}
		cfg.trustedProxy = proxy
	}
	return cfg, nil
}

func openRegistry(cfg config, mail mailSender) (*registry, error) {
	origin, err := url.Parse(cfg.origin)
	if err != nil || origin.Hostname() == "" || origin.User != nil ||
		cfg.origin != origin.Scheme+"://"+origin.Host ||
		(origin.Scheme != "https" && !(origin.Scheme == "http" && origin.Hostname() == "localhost")) {
		return nil, errors.New("IVOIRE_ORIGIN must be an HTTPS origin or an HTTP localhost origin")
	}
	if mail == nil {
		return nil, errors.New("mail sender is required")
	}
	timeout := webauthn.TimeoutConfig{Timeout: time.Minute, TimeoutUVD: time.Minute}
	keys, err := webauthn.New(&webauthn.Config{
		RPDisplayName:         "Ivoire",
		RPID:                  origin.Hostname(),
		RPOrigins:             []string{cfg.origin},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			UserVerification: protocol.VerificationRequired,
			ResidentKey:      protocol.ResidentKeyRequirementPreferred,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
	})
	if err != nil {
		return nil, err
	}
	db, err := openDatabase(cfg.data, cfg.database)
	if err != nil {
		return nil, err
	}
	return &registry{cfg: cfg, host: origin.Host, db: db, keys: keys, mail: mail, now: time.Now}, nil
}

// Resolve existing parents too, so a symlink cannot put the database in the catalogue.
func resolvedPath(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Lstat(path); statErr == nil {
			return "", err
		}
		parent, parentErr := resolvedPath(filepath.Dir(path))
		if parentErr != nil {
			return "", parentErr
		}
		return filepath.Join(parent, filepath.Base(path)), nil
	}
	return resolved, err
}

func openDatabase(dataPath, dbPath string) (*sql.DB, error) {
	dataPath, err := resolvedPath(dataPath)
	if err != nil {
		return nil, err
	}
	dbPath, err = resolvedPath(dbPath)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(dataPath, dbPath)
	if err != nil {
		return nil, err
	}
	if rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return nil, errors.New("IVOIRE_DB must be outside IVOIRE_DATA")
	}
	file, err := os.OpenFile(dbPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}

	dsn := (&url.URL{Scheme: "file", Path: filepath.ToSlash(dbPath)}).String()
	db, err := sql.Open("sqlite", dsn+"?_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	// One connection makes code consumption and rate limits serialize within this process.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func (s *registry) clean(ctx context.Context) error {
	now := s.now().UnixMilli()
	for _, query := range []string{
		`DELETE FROM limits WHERE expires <= ?`,
		`DELETE FROM sessions WHERE expires <= ?`,
		`DELETE FROM devices WHERE expires <= ?`,
	} {
		if _, err := s.db.ExecContext(ctx, query, now); err != nil {
			return err
		}
	}
	return nil
}

func run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	service, err := openRegistry(cfg, sendCode)
	if err != nil {
		return err
	}
	defer service.db.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := &http.Server{
		Addr: cfg.listen, Handler: service,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 16 << 10,
	}
	listener, err := net.Listen("tcp", cfg.listen)
	if err != nil {
		return err
	}
	defer listener.Close()

	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if err := service.clean(ctx); err != nil && ctx.Err() == nil {
				log.Print("Expired records could not be removed")
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()

	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	log.Printf("Songbook listens on %s", listener.Addr())
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
