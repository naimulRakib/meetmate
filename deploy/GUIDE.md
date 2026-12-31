# Putting MeetMate online

For the person who runs MeetMate. One Linux server holds everything: the page, the chat and the database. Allow about two hours,
plus waiting for the domain and the mail account.

This was tried on a Mac with the real https program, and the install script in a sandbox. It has **not** been run on an Oracle
server yet. If a step does something else than described here, stop and look at "When something is wrong".

## 1. Before you start

You need:

- a domain, such as `example.com`
- a mail account for sending codes, such as [Brevo](https://www.brevo.com). Add your domain there and copy the DNS records it
  shows (SPF, DKIM, DMARC) to where you bought the domain. Without them the codes land in spam. Then find the SMTP page: it shows a
  login and lets you make an SMTP key
- the name and the contact email that users will see
- a lawyer's answers to [LEGAL_TODO.md](../LEGAL_TODO.md), before real students come in

## 2. Make the server

At [Oracle Cloud](https://www.oracle.com/cloud/free/), choose Singapore or Mumbai as the home region. It cannot be changed easily.

Create a compute instance:

- Image: **Canonical Ubuntu 24.04**
- Shape: **VM.Standard.A1.Flex** (Ampere), 2 OCPU, 12 GB. Check that the page marks it "Always Free-eligible"
- Let it make an SSH key, and **save the private key file**. It is the only way in

"Out of capacity" is common. Try again later, or at another hour.

Any other Ubuntu server with 2 processors and 4 GB also works. If it is not ARM, add `-arch amd64` in step 5.

## 3. Open the web ports

On the instance page, open its subnet, then the security list. Add two ingress rules: source `0.0.0.0/0`, TCP, destination port
`80`, and the same for `443`. Add nothing else: the admin pages must not be reachable from outside.

## 4. Point the domain at it

Where you bought the domain, add an **A record**: name `@`, value the server's public IP address. Check it from your computer:

    nslookup example.com

Go on when it shows the server's address. That can take from minutes to a few hours.

## 5. Install

On your computer, in the project folder:

    go run ./tools/package
    chmod 600 ~/Downloads/your-key.key
    scp -i ~/Downloads/your-key.key dist/meetmate-linux-arm64.tar.gz ubuntu@SERVER-IP:
    ssh -i ~/Downloads/your-key.key ubuntu@SERVER-IP

Now you are on the server:

    tar xzf meetmate-linux-arm64.tar.gz
    cd meetmate
    sudo ./install.sh

It asks seven questions and ends with the address to open.

## 6. Save the secret key now

    sudo grep EMAIL_HMAC_KEY /opt/meetmate/.env

Put it in a password manager. **Without it a copy of the database is worthless**: nobody would be recognised and every ban would
be gone. Never change it and never send it to anyone.

## 7. Set the admin password

    cd /opt/meetmate
    sudo app/admin-password
    sudo systemctl restart meetmate

To open the admin pages, run this on **your computer** and keep it running:

    ssh -i ~/Downloads/your-key.key -N -L 8081:127.0.0.1:8081 ubuntu@SERVER-IP

Then open http://127.0.0.1:8081 in Chrome or Firefox (not Safari).

## 8. Try it before anyone else does

- Sign in on your phone with your own university mail. Did the code arrive, and not in spam?
- Chat with a friend on mobile data, not your Wi-Fi.
- Report that chat, and find the report in the admin pages.
- Try the camera check. It works now that the site has https.

Then let in one university, 100 to 300 students. Brevo's free plan sends 300 codes a day.

## Every day

- Open the admin pages and handle the reports, threats and under-18 first. Nothing else tells you about them.

## Every week: copy the database to your computer

The server keeps a copy for each day, for 30 days, but on the same disk. If Oracle closes the server they are gone too. On your
computer:

    mkdir -p ~/meetmate-copies
    ssh -i ~/Downloads/your-key.key ubuntu@SERVER-IP 'sudo sh -c "cat \$(ls -t /var/lib/meetmate/*.backup-daily-* | head -1)"' > ~/meetmate-copies/$(date +%F).db
    find ~/meetmate-copies -name '*.db' -mtime +29 -delete

The last line matters: the privacy policy promises that copies are deleted after 30 days. The files hold reported chats, so keep
them on an encrypted disk (FileVault on a Mac) and out of iCloud, Drive and GitHub.

## Updating

Make the package again and repeat step 5. The script asks nothing the second time and keeps the settings and the database. Open
chats get 5 minutes to finish. It writes `/etc/caddy/Caddyfile` anew.

If the new version does not work, go back:

    sudo systemctl stop meetmate
    sudo mv /opt/meetmate/app /opt/meetmate/broken
    sudo mv /opt/meetmate/previous /opt/meetmate/app
    sudo systemctl start meetmate

## Bringing back a copy

    sudo systemctl stop meetmate
    sudo mkdir /var/lib/meetmate/old
    sudo mv /var/lib/meetmate/meetmate.db /var/lib/meetmate/old/
    sudo rm -f /var/lib/meetmate/meetmate.db-wal /var/lib/meetmate/meetmate.db-shm
    sudo install -o meetmate -g meetmate -m 600 THE-COPY.db /var/lib/meetmate/meetmate.db
    sudo systemctl start meetmate

Delete the `old` folder once all is well.

## Changing a setting

    sudo nano /opt/meetmate/.env
    sudo systemctl restart meetmate

For example `OPEN_HOURS=21:00-23:00`, so that people are there at the same time.

## When something is wrong

| What you see | Look here |
|---|---|
| The page does not open | `sudo systemctl status meetmate caddy` |
| MeetMate does not start | `sudo journalctl -u meetmate -n 30`: the last line says which setting is missing |
| A certificate warning | Step 3 and 4: ports 80 and 443 open, and the A record right. Then `sudo journalctl -u caddy -n 30` |
| No codes arrive | `sudo journalctl -u meetmate -n 30`, then the log on your mail provider's page. "sender refused": the domain is not confirmed there |
| "DAILY BACKUP FAILED" in the log | The disk is probably full: `df -h` |
