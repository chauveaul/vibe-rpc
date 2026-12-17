{
  lib,
  buildGoModule,
  installShellFiles,
  stdenv,
  # VibeNotch on Linux: a Python + GTK 3 panel, wrapped with its dependencies.
  python3,
  gtk3,
  gtk-layer-shell,
  gobject-introspection,
  librsvg,
  wrapGAppsHook3,
}:

let
  vibenotchPython = python3.withPackages (ps: [
    ps.pygobject3
    ps.pycairo
  ]);
in
buildGoModule (finalAttrs: {
  pname = "vibe-rpc";
  # Keep in step with the release tag; the release workflow refuses to
  # publish when they differ.
  version = "2.12.0";

  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../go.mod
      ../go.sum
      ../cmd
      ../internal
      ../linux # the Linux VibeNotch, embedded in the binary
    ];
  };

  # Update when go.sum changes: set to lib.fakeHash, run `nix build`, and
  # copy the hash from the error.
  vendorHash = "sha256-AeWNe4y7EeBLuPV1tf1uXsbI+/8qytj7TO8K6rOq8wc=";

  subPackages = [ "cmd/vibe-rpc" ];

  env.CGO_ENABLED = 0;

  ldflags = [
    "-s"
    "-w"
    "-X github.com/chauveaul/vibe-rpc/internal/paths.Version=${finalAttrs.version}"
  ];

  nativeBuildInputs = [
    installShellFiles
  ]
  ++ lib.optionals stdenv.hostPlatform.isLinux [
    gobject-introspection
    wrapGAppsHook3
  ];

  buildInputs = lib.optionals stdenv.hostPlatform.isLinux [
    gtk3
    gtk-layer-shell
    librsvg
  ];

  # Only the VibeNotch launcher gets the GTK environment; wrapping the Go
  # binary itself would change the path hooks and autostart point at.
  dontWrapGApps = true;

  postInstall =
    lib.optionalString (stdenv.buildPlatform.canExecute stdenv.hostPlatform) ''
      installShellCompletion --cmd vibe-rpc \
        --bash <($out/bin/vibe-rpc completion bash) \
        --fish <($out/bin/vibe-rpc completion fish) \
        --zsh <($out/bin/vibe-rpc completion zsh)
    ''
    + lib.optionalString stdenv.hostPlatform.isLinux ''
      # The same files the binary embeds (see linux/vibenotch/embed.go): python3
      # runs the directory through its __main__.py.
      install -Dm644 -t $out/share/vibe-rpc/vibenotch linux/vibenotch/__main__.py
      install -Dm644 -t $out/share/vibe-rpc/vibenotch/vibenotch linux/vibenotch/vibenotch/*.py
    '';

  # vibe-rpc finds <prefix>/libexec/vibe-rpc/vibenotch next to its binary.
  postFixup = lib.optionalString stdenv.hostPlatform.isLinux ''
    makeWrapper ${vibenotchPython.interpreter} $out/libexec/vibe-rpc/vibenotch \
      "''${gappsWrapperArgs[@]}" \
      --add-flags $out/share/vibe-rpc/vibenotch
  '';

  meta = {
    description = "Discord Rich Presence and local coding stats for AI coding agents";
    homepage = "https://github.com/chauveaul/vibe-rpc";
    changelog = "https://github.com/chauveaul/vibe-rpc/releases/tag/v${finalAttrs.version}";
    license = lib.licenses.mit;
    mainProgram = "vibe-rpc";
    platforms = lib.platforms.unix;
  };
})
