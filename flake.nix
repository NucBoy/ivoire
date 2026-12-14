{
  description = "Play piano, practise songs and record a take";
  inputs = {
    nixpkgs.url = "https://flakehub.com/f/NixOS/nixpkgs/0.2611";
    git-hooks = {
      url = "https://flakehub.com/f/cachix/git-hooks.nix/0.1";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    formula = {
      url = "github:sachahjkl/formula/f4e5dee295fb9a45364d0a31b2c5a8b799255d68";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    trame = {
      url = "github:sachahjkl/trame/4d85751fbdb1a12aa0c94867fb329d32934c42b4";
      inputs = {
        nixpkgs.follows = "nixpkgs";
        formula.follows = "formula";
        git-hooks.follows = "git-hooks";
      };
    };
  };
  outputs = {
    nixpkgs,
    git-hooks,
    formula,
    trame,
    ...
  }: let
    system = "x86_64-linux";
    pkgs = nixpkgs.legacyPackages.${system};
    hooks = git-hooks.lib.${system}.run {
      package = pkgs.prek;
      src = ./.;
      hooks = {
        alejandra.enable = true;
        deadnix.enable = true;
        statix.enable = true;
      };
    };
    runtime = with pkgs; [alsa-lib libpulseaudio vulkan-loader mesa libxkbcommon wayland libx11 libxcb libxcb-cursor fontconfig freetype dbus];
    tools = [formula.packages.${system}.default pkgs.clang pkgs.lld pkgs.pigz];
    native = trame.packages.${system}.native-rust;
    registry = pkgs.buildGoModule {
      pname = "ivoire-songbook";
      version = "0.1.0";
      src = ./registry;
      vendorHash = "sha256-GXwfVopAnA2xLk1Gv0IoDVtXN0k4QiPqOoWA0YpRD90=";
      env.CGO_ENABLED = "0";
    };
    bank = pkgs.fetchurl {
      url = "https://github.com/sachahjkl/ivoire/releases/download/flac-1/ivoire.ivp";
      # Use the same hash as the Windows workflow.
      sha256 = "61d66077dbe90da7ca329a340bcc676864244f63442bc7dd71c41aa1f3872d9e";
    };
    vcsl = pkgs.fetchurl {
      url = "https://github.com/sachahjkl/ivoire/releases/download/flac-1/ivoire-vcsl.ivp";
      # Use the same hash as the Windows workflow.
      sha256 = "43640df28ed3a1badbefcb9cfd5747469b00207962ed0ab8dc14f27d068b8dfd";
    };
    ivoire = development:
      pkgs.stdenv.mkDerivation {
        name =
          if development
          then "ivoire-dev"
          else "ivoire";
        meta.mainProgram = "ivoire";
        src = pkgs.lib.fileset.toSource {
          root = ./.;
          fileset = pkgs.lib.fileset.unions [./src ./tools ./build.sh ./site ./web];
        };
        nativeBuildInputs = tools ++ [pkgs.makeWrapper];
        buildInputs = [pkgs.fontconfig];
        TRAME = "${trame}";
        TRAME_NATIVE_PREBUILT = "${native}";
        IVOIRE_BANK = "${bank}";
        IVOIRE_VCSL = "${vcsl}";
        buildPhase = ''
          export HOME="$TMPDIR"
          export LD_LIBRARY_PATH=${pkgs.lib.makeLibraryPath runtime}
          export VK_DRIVER_FILES=${pkgs.mesa}/share/vulkan/icd.d/lvp_icd.x86_64.json
          bash build.sh ${
            if development
            then "test"
            else "test-distribution"
          }
          ./build/ivoiretool site
        '';
        installPhase = ''
          install -Dm755 build/ivoire "$out/bin/ivoire"
          ln -s "$IVOIRE_BANK" "$out/bin/ivoire.ivp"
          ln -s "$IVOIRE_VCSL" "$out/bin/ivoire-vcsl.ivp"
          install -Dm644 web/ivoire.desktop "$out/share/applications/ivoire.desktop"
          install -Dm644 web/ivoire.svg "$out/share/icons/hicolor/scalable/apps/ivoire.svg"
          wrapProgram "$out/bin/ivoire" --prefix LD_LIBRARY_PATH : "${pkgs.lib.makeLibraryPath runtime}"
          mkdir -p "$out/share/ivoire"
          cp -r build/site "$out/share/ivoire/"
          cp src/assets/*.txt "$out/share/ivoire/"
        '';
      };
  in {
    packages.${system} = {
      inherit registry;
      dockerImage = pkgs.dockerTools.buildLayeredImage {
        name = "ivoire-songbook";
        tag = "local";
        contents = [pkgs.cacert];
        config = {
          User = "10001:10001";
          Entrypoint = ["${registry}/bin/registry"];
          Env = ["SSL_CERT_FILE=/etc/ssl/certs/ca-bundle.crt"];
        };
      };
      default = ivoire false;
      dev = ivoire true;
    };
    checks.${system} = {
      inherit registry;
      build = ivoire false;
      pre-commit = hooks;
    };
    formatter.${system} = pkgs.alejandra;
    devShells.${system}.default = pkgs.mkShell {
      packages = tools ++ hooks.enabledPackages ++ [pkgs.alsa-utils pkgs.flac pkgs.go];
      buildInputs = [pkgs.fontconfig];
      TRAME = "${trame}";
      TRAME_NATIVE_PREBUILT = "${native}";
      IVOIRE_BANK = "${bank}";
      IVOIRE_VCSL = "${vcsl}";
      shellHook =
        hooks.shellHook
        + ''
          export LD_LIBRARY_PATH=${pkgs.lib.makeLibraryPath runtime}
          export TRAME_TEST_LAVAPIPE=${pkgs.mesa}/share/vulkan/icd.d/lvp_icd.x86_64.json
        '';
    };
  };
}
