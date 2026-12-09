class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.13.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.13.0/reeve_darwin_arm64.tar.gz"
      sha256 "03da0b5d3d536452ae83c6429c8a4145b792a0678adf0c6da7017ec2b1988b29"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.13.0/reeve_darwin_amd64.tar.gz"
      sha256 "590a6089256c134a11f415fa3acec5c6ac9c12881ef779de96da88d744ec0dff"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.13.0/reeve_linux_arm64.tar.gz"
      sha256 "10fd7eacb985de5528bc4e403d65aafc1d5718760df242c6f6976f75580a839a"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.13.0/reeve_linux_amd64.tar.gz"
      sha256 "1ecf6d9bb76ba3242a07808f40c6feab43ff55181c04a8c3e71a2857ca1abbbc"
    end
  end

  def install
    bin.install "bin/reeve"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/reeve version")
  end
end
