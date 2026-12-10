class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.19.2"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.19.2/reeve_darwin_arm64.tar.gz"
      sha256 "f9cfdbbd7cd443cbf9cd157a6ab7e23ad4ca20f7e073219faed781af690429f6"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.19.2/reeve_darwin_amd64.tar.gz"
      sha256 "965bd8a59ae1eebf84236fc835593745aaaae41931e1f6fff22084ae70e5f9de"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.19.2/reeve_linux_arm64.tar.gz"
      sha256 "79b6d11e1a51d28fa43bc592e384ae4b2e0a25d16ab50628c04588bffe331ce0"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.19.2/reeve_linux_amd64.tar.gz"
      sha256 "88bc32c4a183f5a5bb85d571c400a2f9ae0f0f652c7045f3ef6c22de46f56e52"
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
