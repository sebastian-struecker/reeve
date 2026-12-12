class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.24.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.24.0/reeve_darwin_arm64.tar.gz"
      sha256 "104ecf079a4a420c57f448ac5d86a601b6f57de6968804afd85d312a2c690515"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.24.0/reeve_darwin_amd64.tar.gz"
      sha256 "6fe24837eeb9f26d7d749265f22107b4b3b9adb9d3c24ef8c0a8fb00d1d7e547"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.24.0/reeve_linux_arm64.tar.gz"
      sha256 "aba34ab92cd67e5b945e8c2f838e4804a90cf5f2924add03e39477aa75bcf025"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.24.0/reeve_linux_amd64.tar.gz"
      sha256 "c8035ffe1004b4fe4dbd3f6a8456fc28528c221ed3c81b0a35364b154f12d64b"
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
