compose() { docker compose -p "$QA_MIDDLEWARE" -f scripts/desktop-ssh/compose.yml "$@"; }
compose up -d --wait
QA_PROBE_ID="$(compose ps -q probe)"
QA_TTY_ID="$(compose ps -q tty)"
export QA_PROBE_ID QA_TTY_ID
test "${#QA_PROBE_ID}" = 64
test "${#QA_TTY_ID}" = 64
