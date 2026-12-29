scp -r u.go go.mod manifest.webmanifest icon.svg templates/ www:u/
ssh www killall u
ssh www "cd u && go mod tidy && go build u.go && ./u &" &
