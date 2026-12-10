class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.19.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.19.0/reeve_darwin_arm64.tar.gz"
      sha256 "567758e9ef02881e1fdc97422efad049a087c4ad9714a83e0a7709da56432244"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.19.0/reeve_darwin_amd64.tar.gz"
      sha256 "4e1c806d429b3eb8f1667c3459514cf54a396fde6bd8448576ee89b19f6b03ce"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.19.0/reeve_linux_arm64.tar.gz"
      sha256 "d07a1834a7cfb6c27d961d716aa806042f0629ea79339ef1a86e2721635041ec"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.19.0/reeve_linux_amd64.tar.gz"
      sha256 "ac3a73692afd27ff5de59b0186f86d3db537183121309e6249eeaf33952fabb1"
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
