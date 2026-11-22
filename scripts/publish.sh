scp u.go www:u/
ssh www killall u
ssh www "cd u && go build u.go && ./u &" &
