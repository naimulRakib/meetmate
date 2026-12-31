#!/usr/bin/env bash
# Sets up MeetMate on Ubuntu 22.04 or 24.04, or updates it. Run as root from the
# unpacked package: sudo ./install.sh
# An update keeps the settings and the database.
set -euo pipefail
cd "$(dirname "$0")"

R="${TEST_ROOT:-}" # only for trying this script without touching the computer
HOME_DIR="$R/opt/meetmate"
ENV_FILE="$HOME_DIR/.env"

if [ -z "$R" ] && [ "$(id -u)" != 0 ]; then
	echo "Run it with sudo: sudo ./install.sh"; exit 1
fi
command -v apt-get >/dev/null || { echo "This script is for Ubuntu."; exit 1; }
runs=0
./app/admin-password -h >/dev/null 2>&1 || runs=$?
if [ "$runs" = 126 ]; then
	echo "This package is for another kind of processor. Make it with: go run ./tools/package -arch amd64"; exit 1
fi

ask() { # name, question: a value given in the environment is not asked for
	local value="${!1:-}"
	while [ -z "$value" ]; do read -rp "$2: " value; done
	printf -v "$1" %s "$value"
}

if [ ! -f "$ENV_FILE" ]; then
	echo "A few questions. The answers go only into $ENV_FILE on this server."
	ask DOMAIN "Your domain, without https (such as example.com)"
	[[ "$DOMAIN" =~ ^[a-z0-9]([a-z0-9.-]*[a-z0-9])?\.[a-z]{2,}$ ]] || { echo "That is not a domain."; exit 1; }
	ask OPERATOR_NAME "Who runs this (users see it)"
	ask CONTACT_EMAIL "Contact email (users see it)"
	ask SMTP_HOST "Mail server (Brevo: smtp-relay.brevo.com)"
	ask SMTP_USER "Mail login (shown on Brevo's SMTP page)"
	if [ -z "${SMTP_PASSWORD:-}" ]; then read -rsp "Mail SMTP key (nothing is shown while you paste): " SMTP_PASSWORD; echo; fi
	ask SMTP_FROM "Send codes from (such as code@$DOMAIN)"
fi

echo "== Programs"
export DEBIAN_FRONTEND=noninteractive
apt-get update -q
apt-get install -qy curl gpg ca-certificates iptables-persistent unattended-upgrades
if ! command -v caddy >/dev/null; then
	mkdir -p "$R/usr/share/keyrings" "$R/etc/apt/sources.list.d"
	curl -fsSL https://dl.cloudsmith.io/public/caddy/stable/gpg.key | gpg --batch --yes --dearmor -o "$R/usr/share/keyrings/caddy-stable-archive-keyring.gpg"
	curl -fsSL https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt -o "$R/etc/apt/sources.list.d/caddy-stable.list"
	apt-get update -q
	apt-get install -qy caddy
fi

echo "== Settings"
id meetmate >/dev/null 2>&1 || useradd --system --home-dir /opt/meetmate --shell /usr/sbin/nologin meetmate
mkdir -p "$HOME_DIR"
if [ ! -f "$ENV_FILE" ]; then
	# Written aside and moved, so an interrupted run never leaves half a file.
	( umask 077
	  key="$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')"
	  cat > "$ENV_FILE.new" <<-END
	APP_ORIGIN=https://$DOMAIN
	LISTEN_ADDR=127.0.0.1:8080
	TRUST_PROXY=1
	EMAIL_HMAC_KEY=$key
	DB_PATH=/var/lib/meetmate/meetmate.db
	DAILY_BACKUP=1
	WEB_DIR=/opt/meetmate/app/web
	FILTER_DIR=/opt/meetmate/app/config/filter
	ADMIN_ADDR=127.0.0.1:8081
	OPERATOR_NAME=$OPERATOR_NAME
	CONTACT_EMAIL=$CONTACT_EMAIL
	SMTP_HOST=$SMTP_HOST
	SMTP_PORT=${SMTP_PORT:-587}
	SMTP_USER=$SMTP_USER
	SMTP_PASSWORD=$SMTP_PASSWORD
	SMTP_FROM=$SMTP_FROM
	OPEN_HOURS=
	OPEN_TIMEZONE=Asia/Dhaka
	END
	)
	chown root:meetmate "$ENV_FILE.new"
	chmod 640 "$ENV_FILE.new"
	mv "$ENV_FILE.new" "$ENV_FILE"
fi
DOMAIN="$(sed -n 's|^APP_ORIGIN=https://||p' "$ENV_FILE")"

echo "== MeetMate"
if [ -d "$HOME_DIR/app" ]; then
	echo "Stopping the old version. Open chats get up to 5 minutes to finish."
	systemctl stop meetmate || true
	rm -rf "$HOME_DIR/previous"
	mv "$HOME_DIR/app" "$HOME_DIR/previous"
fi
cp -R app "$HOME_DIR/app"
chown -R root:root "$HOME_DIR/app"
chmod -R u=rwX,go=rX "$HOME_DIR/app"
mkdir -p "$R/etc/systemd/system" "$R/etc/caddy"
cp meetmate.service "$R/etc/systemd/system/meetmate.service"
systemctl daemon-reload
systemctl enable meetmate
systemctl restart meetmate

echo "== https"
if [ -f "$R/etc/caddy/Caddyfile" ] && ! grep -q "https for MeetMate" "$R/etc/caddy/Caddyfile"; then
	cp "$R/etc/caddy/Caddyfile" "$R/etc/caddy/Caddyfile.before-meetmate"
fi
sed "s/^DOMAIN /$DOMAIN /" Caddyfile > "$R/etc/caddy/Caddyfile"
systemctl enable caddy
systemctl restart caddy

# Oracle's Ubuntu refuses everything but SSH until told otherwise.
for port in 80 443; do
	iptables -C INPUT -p tcp --dport $port -j ACCEPT 2>/dev/null || iptables -I INPUT 1 -p tcp --dport $port -j ACCEPT
done
netfilter-persistent save

for _ in $(seq 20); do
	if curl -fsS http://127.0.0.1:8080/api/me >/dev/null 2>&1; then
		echo
		echo "MeetMate is running. Open https://$DOMAIN (the first certificate can take a minute)."
		exit 0
	fi
	sleep 1
done
echo
echo "MeetMate did not start. This says why:"
journalctl -u meetmate -n 15 --no-pager
exit 1
