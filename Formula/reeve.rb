class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.26.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.26.0/reeve_darwin_arm64.tar.gz"
      sha256 "210d0e16a6733e6a3a4bb5cfce4f748286330b1c711a6128ecf0a04399e2d505"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.26.0/reeve_darwin_amd64.tar.gz"
      sha256 "7ff95d40fc0a2f020ab6250951c35f9504853b5fceab2aed7ddaedd132fd1951"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.26.0/reeve_linux_arm64.tar.gz"
      sha256 "f1e93ae433fa2d803fd35bdda2a55bb568079482a4c95b104b3b42a98942aa67"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.26.0/reeve_linux_amd64.tar.gz"
      sha256 "f7baaab69cd99f8940cca38667e46fc79dfe936f5642ce955bebfd9fd387b6ed"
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
