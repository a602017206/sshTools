#!/usr/bin/env bash
# 在新建的临时目录中编译原生桌面测试，不修改仓库内的构建产物。
set -euo pipefail
stage="$1"
suite="${2:-database}"
[[ "$suite" == database || "$suite" == middleware || "$suite" == ssh ]] || exit 2
mkdir "$stage"
mkdir "$stage/frontend"
cp -R internal ./*.go go.mod go.sum "$stage/"
sed -i '' '/OnStartup:  *onStartup,/a\
        OnDomReady: desktopTest,
' "$stage/main.go"
grep -q 'OnDomReady: desktopTest' "$stage/main.go"
if [[ "$suite" == database ]]; then
  sed -i '' 's/runtime.OpenFileDialog(/qaOpen(/g; s/runtime.SaveFileDialog(/qaSave(/g' "$stage/app_table_transfer.go" "$stage/sql_file.go"
  cp scripts/desktop-db/runner.go.in "$stage/dialogs.go"
elif [[ "$suite" == ssh ]]; then
  sed -i '' 's/return service.ReadClipboardFilePaths()/return nil, nil/g; s/runtime.OpenMultipleFilesDialog(/qaFiles(/g; s/runtime.OpenDirectoryDialog(/qaDirectory(/g; s/runtime.OpenFileDialog(/qaKey(/g; s/runtime.SaveFileDialog(/qaExport(/g' "$stage/app.go"
  cp scripts/desktop-ssh/fixture.go.in "$stage/ssh_fixture.go"
  cp scripts/desktop-ssh/link.go.in "$stage/ssh_link.go"
fi
cp scripts/desktop-qa/runner.go.in "$stage/runner.go"
(cd frontend && ./node_modules/.bin/vite build --outDir "$stage/frontend/build")
cp "${JDBC_AGENT_JAR:-jdbc-agent/build/libs/sshtools-jdbc-agent-all.jar}" "$stage/frontend/build/jdbc-agent.jar"
(cd "$stage" && go build -ldflags "-X main.desktopSuite=$suite -extldflags=-Wl,-framework,UniformTypeIdentifiers" -tags desktop,production -o AHaDatabaseQA .)
