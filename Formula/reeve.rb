class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.18.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.18.0/reeve_darwin_arm64.tar.gz"
      sha256 "17fda82e9d5d248579febe6bad3ae29f15cf85b90bbc76a3d8a46bc8fbb22f0a"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.18.0/reeve_darwin_amd64.tar.gz"
      sha256 "d87c7f964e6cb1a389726817f0633f60dca2573fe130c4901068e47619bfbcef"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.18.0/reeve_linux_arm64.tar.gz"
      sha256 "4efed9df0bca72f33a3956d9b35481cbe3d321d600348fa1c0104c73fd93e0b6"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.18.0/reeve_linux_amd64.tar.gz"
      sha256 "faf6e276e639e99c5c190ccb1daa7ddbc559f72b28fc32451cfc46feb3a5ea62"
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
