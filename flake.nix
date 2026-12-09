{
  description = "Dark PWA - preact-iso SSR";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs = { self, nixpkgs }:
    let
      supportedSystems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      forAllSystems = nixpkgs.lib.genAttrs supportedSystems;
    in
    {
      packages = forAllSystems (system:
        let
          pkgs = nixpkgs.legacyPackages.${system};

          # Vite build (client + SSR bundle + PWA). dist/ is the build output.
          web = pkgs.buildNpmPackage {
            pname = "dark-pwa-web";
            version = "0.1.0";
            src = ./.;

            npmDeps = pkgs.importNpmLock { npmRoot = ./.; };
            npmConfigHook = pkgs.importNpmLock.npmConfigHook;

            installPhase = ''
              runHook preInstall
              mkdir -p $out
              cp -r dist $out/dist
              runHook postInstall
            '';
          };
        in
        rec {
          dark-pwa = pkgs.buildGoModule {
            pname = "dark-pwa";
            version = "0.1.0";
            src = ./.;
            subPackages = [ "cmd" ];
            vendorHash = null;

            # Bundle the built web assets next to the binary so the server
            # finds dist/ at runtime (dist/routes.json is generated at build time).
            # node is needed at runtime for the SSR bridge (entry-server.js).
            postInstall = ''
              mkdir -p $out/share/dark-pwa
              cp -r ${web}/dist $out/share/dark-pwa/dist
              mv $out/bin/cmd $out/bin/dark-pwa
              wrapProgram $out/bin/dark-pwa \
                --chdir $out/share/dark-pwa \
                --prefix PATH : ${pkgs.lib.makeBinPath [ pkgs.nodejs_22 ]}
            '';
            nativeBuildInputs = [ pkgs.makeWrapper ];
          };

          default = dark-pwa;
        });

      apps = forAllSystems (system: {
        default = {
          type = "app";
          program = "${self.packages.${system}.default}/bin/dark-pwa";
        };
      });

      devShells = forAllSystems (system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          default = pkgs.mkShell {
            packages = with pkgs; [ go gopls gotools go-tools nodejs_22 ];
          };
        });
    };
}
