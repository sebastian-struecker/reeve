class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.23.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.23.0/reeve_darwin_arm64.tar.gz"
      sha256 "4327ac9e75ef10ab6839bb2f889a044f3ce1be33d864ef872bfc3a6f851c6dfe"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.23.0/reeve_darwin_amd64.tar.gz"
      sha256 "838c48f761208381d9514bffc26bf5c29f4d38c7a6f081da0cc2444ef0e11ecc"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.23.0/reeve_linux_arm64.tar.gz"
      sha256 "744b33f4c861b009bc25ea20068437c28567759f38cc1ac32901e8e9bd794474"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.23.0/reeve_linux_amd64.tar.gz"
      sha256 "95356189130bcb44579cc19ac9aa802582add9604d0226d02f1688c7b87452e0"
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
