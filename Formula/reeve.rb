class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.16.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.16.0/reeve_darwin_arm64.tar.gz"
      sha256 "53075a5315b814dda5f9fcfda3389974b316974a151cee2026b0c06682dab358"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.16.0/reeve_darwin_amd64.tar.gz"
      sha256 "fb67415486490cea649b7c72135fc54ef2257410093ad109ccf6394764b0e521"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.16.0/reeve_linux_arm64.tar.gz"
      sha256 "dcd15cd4131399dee2bc5984129bf610d4866228c895ca81d57102923e59cc4a"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.16.0/reeve_linux_amd64.tar.gz"
      sha256 "9e96ad0d9736b8235f0c35bf0027874f4533b56275f03e175c79d7167ed54fae"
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
