{
  description = "Play piano and learn jazz changes";
  inputs = {
    nixpkgs.url = "https://flakehub.com/f/NixOS/nixpkgs/0.2611";
    git-hooks = {
      url = "https://flakehub.com/f/cachix/git-hooks.nix/0.1";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    formula = {
      url = "github:sachahjkl/formula/bbef3a5df11ffb6f86ba3d9afafa85baea810e7d";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    trame = {
      url = "github:sachahjkl/trame/7b20e3a68a57603debe312a4f2aeb806fde16954";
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
    bank = pkgs.fetchurl {
      url = "https://github.com/sachahjkl/ivoire/releases/download/accurate-6.3/ivoire.ivp";
      # Use the same hash as the Windows workflow.
      sha256 = "d5f2e6e875d9d9b41d0ec840060cd5b5bf6fde2d8d5c8aabee8a9ea1c5c2b80a";
    };
    vcsl = pkgs.fetchurl {
      url = "https://github.com/sachahjkl/ivoire/releases/download/vcsl-1/ivoire-vcsl.ivp";
      # Use the same hash as the Windows workflow.
      sha256 = "3ddcd4e86bbb53d2a8c2d43e0e7fe51583f9b1a7e7e8e00ce0ddb728d05fac62";
    };
    ivoire = pkgs.stdenv.mkDerivation {
      name = "ivoire";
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
        bash build.sh test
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
    packages.${system}.default = ivoire;
    checks.${system} = {
      build = ivoire;
      pre-commit = hooks;
    };
    formatter.${system} = pkgs.alejandra;
    devShells.${system}.default = pkgs.mkShell {
      packages = tools ++ hooks.enabledPackages ++ [pkgs.alsa-utils];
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
