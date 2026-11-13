# zrok startup bot

Telegram bot to manage zrok shares.  
Note that I am explicitly NOT adding support to add or remove 
shares from within the bot (too dangerous to expose out on telegram,
even with a chat whitelist)

## TODO:
1. command to start share
2. command to stop share
3. command to restart share
4. test that HTTP traffic works
5. encrypted share token sharing
6. build CLI to connect with encrypted tokens

## DONE:
1. command to list shares
2. command to get chat ID (`chat_details`)
3. command to list shares
4. only reply to whitelisted chat IDs