scp -r u.go manifest.webmanifest icon.svg templates/ www:u/
ssh www killall u
ssh www "cd u && go build u.go && ./u &" &
