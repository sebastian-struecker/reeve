class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.14.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.14.0/reeve_darwin_arm64.tar.gz"
      sha256 "d55de9eb549f4e71ecbf849abde477a56c762795ee07fd1fe7c4c89be21174ca"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.14.0/reeve_darwin_amd64.tar.gz"
      sha256 "0ef8bdb51f858a249fdf1c46086fc29beb09cb3c9ee1f250974a43b983fc6a2c"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.14.0/reeve_linux_arm64.tar.gz"
      sha256 "d93b40dc770a7051e40b0ba9ee2cb7a0bf7cc217e0fd4b1384aaf53369338308"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.14.0/reeve_linux_amd64.tar.gz"
      sha256 "6d2aa4f5fc7e6fb8575a2cbfb877816ee307c76481d715bb507e5a7a89e076fb"
    end
  end

  def install
    bin.install "bin/reeve"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/reeve version")
  end
end
