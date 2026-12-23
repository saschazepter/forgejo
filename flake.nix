{
  inputs = {
    nixpkgs.url = "https://channels.nixos.org/nixos-unstable/nixexprs.tar.zst";
  };
  outputs =
    { self, nixpkgs }:
    {
      devShells = builtins.mapAttrs (system: pkgs: {
        default = import ./shell.nix { inherit pkgs; };
      }) nixpkgs.legacyPackages;
      formatter = builtins.mapAttrs (system: pkgs: pkgs.nixfmt) nixpkgs.legacyPackages;
    };
}
