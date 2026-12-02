# Master copy of the macOS-only Homebrew formula: sync into the homebrew-tap
# repo (github.com/chdaliu/homebrew-tap) after each release, or install locally
# with `brew install --build-from-source ./Formula/narthex.rb`.
# sha256 values come from the release SHA256SUMS.
class Narthex < Formula
  desc "Lightweight web dashboard to launch and stop local apps"
  homepage "https://github.com/chdaliu/narthex"
  license "MIT"

  livecheck do
    url :stable
    regex(/^v?(\d+(?:\.\d+)+)$/i)
    strategy :github_latest
  end

  # macOS-only release: the Homebrew tap ships the two darwin builds and no
  # Linux bottles/tarballs.
  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/chdaliu/narthex/releases/download/v0.8.0/narthex_0.8.0_darwin_arm64.tar.gz"
      sha256 "515c889ade6d9e9d3e6925674df560a2f7bdc16c5433dabf16ae8d3a1c364d9d"
    else
      url "https://github.com/chdaliu/narthex/releases/download/v0.8.0/narthex_0.8.0_darwin_amd64.tar.gz"
      sha256 "82f76e3cc1d70d0fbbc6b4bdbd43a883114e6bde6770d93193022d64d6a54231"
    end
  end

  # The service block makes `brew services start narthex` available as an
  # alternative to the built-in `narthex autostart install` launchd job.
  # narthex detects the brew job (homebrew.mxcl.narthex plist) and disables
  # its own toggle, so the two mechanisms never double-start serve.
  service do
    run [opt_bin/"narthex", "serve"]
    keep_alive true
  end

  def install
    bin.install "narthex"
  end

  def caveats
    <<~EOS
      First run creates the config and prints a random password:
        narthex serve
      Auto-start at login — pick ONE:
        narthex autostart install
        brew services start narthex
      The dashboard's start-at-login toggle disables itself while the
      brew service is active. After a `brew upgrade`, re-run
      `narthex autostart install` if you use the built-in job
      (the launchd job points at the old Cellar path).
    EOS
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/narthex version")
  end
end
