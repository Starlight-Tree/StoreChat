{
  description = "StoreChat の開発ツール。開発コンテナと CI が、ここから同じ版を入れる（docs/adr/0050-nix-tools.md）";

  # 版は、隣の flake.lock が固定する。上げ方は docs/adr/0050-nix-tools.md
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs = { self, nixpkgs }:
    let
      # 開発コンテナ（Apple シリコンの Mac）と、CI（x86_64）
      systems = [ "aarch64-linux" "x86_64-linux" ];
      forAll = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAll (pkgs: {
        default = pkgs.buildEnv {
          name = "storechat-tools";
          paths = with pkgs; [
            go_1_26 # backend/go.mod と同じ版（scripts/tools.sh が確かめる）
            nodejs_24 # npm と npx も入る
            postgresql_18 # psql と、テストの間だけ動かす DB（docs/adr/0085-test-services-per-run.md）。開発用の DB と同じ 18
            hurl
            govulncheck
            air # 手元の scripts/dev.sh watch が使う（docs/adr/0076-dev-watch.md）
          ];
        };
      });
    };
}
