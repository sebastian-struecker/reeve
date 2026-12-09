class Reeve < Formula
  desc "Quality gate for coding agents: guards, checks and a done pipeline"
  homepage "https://github.com/sebastian-struecker/reeve"
  version "0.15.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.15.0/reeve_darwin_arm64.tar.gz"
      sha256 "fc9be3516e149ba7f8cfd5861c0672a862d2a9ca84fe29b3bd4dfd013740dc54"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.15.0/reeve_darwin_amd64.tar.gz"
      sha256 "24f4233ff2d442a5d95f0e4e0b05efdfe86662fca09f48a33a61d92b94dfd2a8"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.15.0/reeve_linux_arm64.tar.gz"
      sha256 "285c642bc470c85104419eeba767d8df763aa9c3ae3f2aac859fe4bef13b8fae"
    end
    on_intel do
      url "https://github.com/sebastian-struecker/reeve/releases/download/v0.15.0/reeve_linux_amd64.tar.gz"
      sha256 "80c40a6a541fc024c9c8faf59eee6d423ca30f77d2b2e5cfd63de0de1d490e9f"
    end
  end

  def install
    bin.install "bin/reeve"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/reeve version")
  end
end
