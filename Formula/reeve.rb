class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.25.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.25.0/reeve_darwin_arm64.tar.gz"
      sha256 "963f6ed925f3bb4660bdce3e0373866dc2037d54fa4217272b71a7903985a7ac"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.25.0/reeve_darwin_amd64.tar.gz"
      sha256 "4ff9f38c544ead3653f07989d3fe8dd071fd93883d671a1ec3d7a4d9cad713b9"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.25.0/reeve_linux_arm64.tar.gz"
      sha256 "cee66f58df3606bf4771d8c735758c0f565e5be166fac23305055430496e4af9"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.25.0/reeve_linux_amd64.tar.gz"
      sha256 "ef15b4a154700d9d7bc28fb8eb0d6ea4817b01bf9d7170ccaa0741c12719caf8"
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
