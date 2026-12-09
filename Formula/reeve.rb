class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.16.1"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.16.1/reeve_darwin_arm64.tar.gz"
      sha256 "56aabcae28a3ea79c6bf9a2f9d098c2504d9c617bf21945b532bcfec064572b2"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.16.1/reeve_darwin_amd64.tar.gz"
      sha256 "06a5f5cbc0488f8449824a23dc949f82bef641961242dd0893a4b7ae25c98c47"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.16.1/reeve_linux_arm64.tar.gz"
      sha256 "a44a0518716ff03edc6f1140db1440154e27c34ddd8990af82fb1dbd2d35b263"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.16.1/reeve_linux_amd64.tar.gz"
      sha256 "3ba385c705e538046660e7345d6ea51e68da10ac0b6b0b8f12adbcd29738e0c3"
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
