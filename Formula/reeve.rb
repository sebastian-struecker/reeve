class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.19.1"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.19.1/reeve_darwin_arm64.tar.gz"
      sha256 "ae922b39af57a76efeb8f48a81cb682a5963ce3c76114abe0b63a872c6c0b1c5"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.19.1/reeve_darwin_amd64.tar.gz"
      sha256 "9faf787a12d4470bd950768e4bad67c9128966251c7e28a717a7c37c5ef62187"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.19.1/reeve_linux_arm64.tar.gz"
      sha256 "3ff2f4fa8e67c5b1382c347a960ed1dd5f9c6e5e6394f945d8a59aa4fc478cb0"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.19.1/reeve_linux_amd64.tar.gz"
      sha256 "b8be98281393152e34b1822f3afeeacb721fcb8854fe3f882cc772cb91e0187e"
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
