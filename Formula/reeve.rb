class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.21.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.21.0/reeve_darwin_arm64.tar.gz"
      sha256 "9538f28eb6496a56c9b7249a548c5ee6587a855a49c7ecd90fe0bbff5ef771ae"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.21.0/reeve_darwin_amd64.tar.gz"
      sha256 "765d4381023b19bae134493d9ca87707ad8f252a1668b72ed36c0cef477e1191"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.21.0/reeve_linux_arm64.tar.gz"
      sha256 "418825daab4d7d403c7411bb82af87ad48d143bce2eb139884a2da60cc3839f6"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.21.0/reeve_linux_amd64.tar.gz"
      sha256 "e88623d231c5d847b843b5e12d8083d613deeac1cef48843e40b150e188edf55"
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
