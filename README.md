# zrok startup bot

Telegram bot to manage zrok shares.  
Note that I am explicitly NOT adding support to add or remove 
shares from within the bot (too dangerous to expose out on telegram,
even with a chat whitelist)

To test tools package, run:  
`go test -race ./tools/ -run 'Test' -v`

Run static nested mutex deadlock detection with:   
`go run ./tools/lockcheck/cmd/lockcheck ./...`

## TODO:
1. command to restart share
2. test that HTTP traffic works
3. encrypted share token sharing
4. build CLI to connect with encrypted tokens

## DONE:
1. command to start share
2. command to stop share
3. command to list shares
4. command to get chat ID (`chat_details`)
5. command to list shares
6. only reply to whitelisted chat IDs