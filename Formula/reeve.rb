class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.22.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.22.0/reeve_darwin_arm64.tar.gz"
      sha256 "e421d8ce9b812d11f0068782721a91e55b53cc429d1b1ec1b17eb1fbce82c574"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.22.0/reeve_darwin_amd64.tar.gz"
      sha256 "40cac8b37bd9f1bb2b82d177e4e95fb3218efd174bbafd9dbc9d932ff670df5e"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.22.0/reeve_linux_arm64.tar.gz"
      sha256 "f40817c0687206e4d20a7355b7d602cde291741708c27a55c915ec9486ff5416"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.22.0/reeve_linux_amd64.tar.gz"
      sha256 "282ec6a5c5d7c3654481e99f0a1738ad800072c0272bab70a9403303c1a79f83"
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
