class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.28.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.28.0/reeve_darwin_arm64.tar.gz"
      sha256 "8bb51e501b3d8a9bbb5f4719f7bbc2ef52746e448e8a4bac67dce2df15e91522"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.28.0/reeve_darwin_amd64.tar.gz"
      sha256 "2e154c4717d6b2e255b5eb7e014866829bc434e48640cf8240998b4c949a6aa9"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.28.0/reeve_linux_arm64.tar.gz"
      sha256 "07197748821f47ca3d056c0887395f5d26af1328704ac5ddbb8a384115ff715e"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.28.0/reeve_linux_amd64.tar.gz"
      sha256 "911a27ca87d1c914faa0dd3b7563106035381f6e69434f8e51480f058561c7a9"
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
