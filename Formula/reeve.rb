class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.17.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.17.0/reeve_darwin_arm64.tar.gz"
      sha256 "121929580c480233cbeebf2189c6bf1f8347bcc13aa09d531c9c862e9c51828e"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.17.0/reeve_darwin_amd64.tar.gz"
      sha256 "e55ad5a7d8ac077d4444a44d9a9ccdafd6c3ed5a7ebdf30d57cd95815b6e42d4"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.17.0/reeve_linux_arm64.tar.gz"
      sha256 "eb33473fd07a33c9276ae7ec406a903ec89e94f00b2397e6ab1a01ab9cf63f75"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.17.0/reeve_linux_amd64.tar.gz"
      sha256 "c8ecabdf254af1ad65cbe420fb460b2e20b1c1477af366f66f9ae544799a183b"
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
