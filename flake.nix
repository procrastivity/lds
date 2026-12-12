{
  # Generated from contrib/binary-flake.nix.in on main by
  # contrib/promote-stable (stable, bin-vX.Y.Z; once per release) and
  # contrib/publish-unstable (unstable; once per build). Do not edit.
  description = "lds unstable v0.0.1-71-g769b6b6, prebuilt binaries";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/ac62194c3917d5f474c1a844b6fd6da2db95077d";

  outputs = { self, nixpkgs }:
    let
      version = "0.0.1-71-g769b6b6";

      # Each build publishes these binaries and no others, so other
      # systems get no package here. To build from source, use the flake
      # on main or at a release tag instead of this branch.
      assets = {
        x86_64-linux = { name = "lds-linux-amd64"; hash = "sha256-dAM6c+7xf18UUNY9EyyhEfzSpSg6791KmJ09De+xIn4="; };
        aarch64-darwin = { name = "lds-darwin-arm64"; hash = "sha256-mkF2qOZsqx58tZc2a82HReoGgZhFSh8vihVJ6Q8TTwU="; };
      };

      forEachSystem = nixpkgs.lib.genAttrs (builtins.attrNames assets);
    in
    {
      packages = forEachSystem (system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          asset = assets.${system};
        in
        {
          default = pkgs.stdenvNoCC.mkDerivation {
            pname = "lds";
            inherit version;
            src = pkgs.fetchurl {
              url = "https://github.com/procrastivity/lds/releases/download/unstable-202612122052-769b6b6/${asset.name}";
              inherit (asset) hash;
            };
            dontUnpack = true;
            # The binary embeds its assets, so the share/ tree that the
            # source flake installs is not needed here.
            installPhase = ''
              runHook preInstall
              install -Dm755 "$src" "$out/bin/lds"
              runHook postInstall
            '';
            meta = {
              mainProgram = "lds";
              platforms = [ system ];
              sourceProvenance = [ nixpkgs.lib.sourceTypes.binaryNativeCode ];
            };
          };
        });

      overlays.default = final: prev: {
        "lds" = self.packages.${prev.system}.default;
      };
    };
}
