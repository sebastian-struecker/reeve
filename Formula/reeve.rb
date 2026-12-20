class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.27.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.27.0/reeve_darwin_arm64.tar.gz"
      sha256 "851ed273e4f6079f10b08115776e70d64ab70c1ebfb12535834fe6aaff265391"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.27.0/reeve_darwin_amd64.tar.gz"
      sha256 "9265f9671dfbd4ac5d953e26c1a9a4f480f5e253f40ce0fccf02a80b49c414f9"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.27.0/reeve_linux_arm64.tar.gz"
      sha256 "656fabf9f379010628f6619d79911f7f1218e2face6a9486379429f2e7a26620"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.27.0/reeve_linux_amd64.tar.gz"
      sha256 "6d011849c4148aa5e7e4ca53fb76e6833aecdca2a3935c275eab270e5ae7a6c7"
    end
  end

  def install
    bin.install "bin/reeve"
    share.install "share/reeve"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/reeve version")
  end
end
