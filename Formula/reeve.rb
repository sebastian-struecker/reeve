class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.20.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.20.0/reeve_darwin_arm64.tar.gz"
      sha256 "cd8697c544d9ac2d4ce16e55b94e4e5714cec45587080f546eb1f9b7e45f8702"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.20.0/reeve_darwin_amd64.tar.gz"
      sha256 "0c8ef3ee7b2db96bc4842f48c46034367b9319a52c88042d56e85c2ad25f85be"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.20.0/reeve_linux_arm64.tar.gz"
      sha256 "c4556a3c77742653c775170b9dd89319c6ec4cfefb559953af23b97eb7b3eee1"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.20.0/reeve_linux_amd64.tar.gz"
      sha256 "8fdd87ea8cc035e03b595d4f808b191903e9d9e50fee5c147a7da8dd2b54401d"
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
