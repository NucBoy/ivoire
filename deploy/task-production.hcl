      env {
        IVOIRE_LISTEN          = "0.0.0.0:8744"
        IVOIRE_TRUSTED_PROXY   = "172.18.0.1"
        IVOIRE_ORIGIN          = "https://songbook.froment.software"
        IVOIRE_DATA            = "/var/lib/ivoire/data"
        IVOIRE_DB              = "/var/lib/ivoire/state/songbook.db"
        IVOIRE_EMAIL_TOKEN_FILE = "/secrets/email-token"
        CLOUDFLARE_ACCOUNT_ID  = "42ac314804f54268aff59de9f030fe33"
      }

      template {
        data                 = "{{ with nomadVar \"nomad/jobs/ivoire-songbook\" }}{{ .email_token }}{{ end }}"
        destination          = "secrets/email-token"
        perms                = "0400"
        uid                  = 10001
        gid                  = 10001
        error_on_missing_key = true
        change_mode          = "restart"
      }
