{
  description = "Play piano and learn jazz changes";
  inputs = {
    nixpkgs.url = "https://flakehub.com/f/NixOS/nixpkgs/0.2611";
    git-hooks = {
      url = "https://flakehub.com/f/cachix/git-hooks.nix/0.1";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    formula = {
      url = "github:sachahjkl/formula/3a45548475a2ff0eaedee88ed428e8ecce18f7b5";
      inputs.nixpkgs.follows = "nixpkgs";
    };
    trame = {
      url = "github:sachahjkl/trame/90680256913a78a0edd9583eac7a0e2e5694e258";
      flake = false;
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
    runtime = with pkgs; [libpulseaudio vulkan-loader mesa libxkbcommon wayland libx11 libxcb libxcb-cursor fontconfig freetype dbus];
    tools = [formula.packages.${system}.default pkgs.clang pkgs.lld];
  in {
    formatter.${system} = pkgs.alejandra;
    checks.${system}.pre-commit = hooks;
    devShells.${system}.default = pkgs.mkShell {
      packages = tools ++ hooks.enabledPackages;
      TRAME = "${trame}";
      shellHook =
        hooks.shellHook
        + ''
          export LD_LIBRARY_PATH=${pkgs.lib.makeLibraryPath runtime}
        '';
    };
  };
}
