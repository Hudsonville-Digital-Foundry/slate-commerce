#!/bin/sh
# Installs Slate in ./slate, or in the folder named by SLATE_DIR. It asks for
# what it needs, or takes it from SLATE_DOMAIN, SLATE_STORE_NAME,
# SLATE_CURRENCY, SLATE_HTTPS and SLATE_AUTO_UPDATES (yes or no).
set -eu
umask 077

# The release workflow fills in the version.
version=${SLATE_VERSION:-unreleased}
releases=${SLATE_RELEASES:-https://github.com/Hudsonville-Digital-Foundry/slate-commerce/releases}
folder=${SLATE_DIR:-slate}

fail() { printf '%s\n' "$*" >&2; exit 1; }

# The script itself may come in through standard input, so ask the terminal...
ask() {
    printf '%s' "$1" > /dev/tty 2>/dev/null || fail "There is no terminal to ask questions in. Set SLATE_DOMAIN, SLATE_STORE_NAME, SLATE_CURRENCY, SLATE_HTTPS and SLATE_AUTO_UPDATES."
    read -r answer < /dev/tty
    printf '%s' "${answer:-$2}"
}

random() { head -c 32 /dev/urandom | base64 | tr -d '\n'; }

main() {
    command -v curl > /dev/null || fail "Install curl first."
    if ! command -v docker > /dev/null && [ "$(uname -s)" = Linux ] && [ "$(id -u)" = 0 ] && ( : > /dev/tty ) 2> /dev/null; then
        case $(ask 'Slate runs in Docker, which this server doesn'"'"'t have. Install it now? [yes]: ' yes) in
            [Yy]*) curl -fsSL https://get.docker.com | sh || fail "Docker couldn't be installed. See https://docs.docker.com/engine/install/" ;;
        esac
    fi
    docker compose version > /dev/null 2>&1 || fail "Install Docker with Compose first: https://docs.docker.com/engine/install/"
    docker info > /dev/null 2>&1 || fail "Docker isn't running, or you aren't allowed to use it. Try again with sudo."
    [ "$version" != unreleased ] || fail "Use install.sh from a release, or set SLATE_VERSION."
    [ ! -e "$folder/.env" ] || fail "Slate is already installed in $folder. To update it, run $folder/slate update."

    domain=${SLATE_DOMAIN:-$(ask 'Domain of your store, such as shop.example.com: ' '')}
    case $domain in
        '' | *[!A-Za-z0-9.-]*) fail "\"$domain\" isn't a domain. Leave out https:// and anything after the name." ;;
    esac
    name=${SLATE_STORE_NAME:-$(ask 'Name of your store: ' 'My Store')}
    case $name in
        *[\"\\\$\`]*) fail 'The name can'"'"'t contain ", \, $ or `.' ;;
    esac
    currency=${SLATE_CURRENCY:-$(ask 'Currency, which you can'"'"'t change later [USD]: ' USD)}
    currency=$(printf '%s' "$currency" | tr '[:lower:]' '[:upper:]')
    case $currency in
        [A-Z][A-Z][A-Z]) ;;
        *) fail "\"$currency\" isn't a currency code, such as USD." ;;
    esac
    https=${SLATE_HTTPS:-$(ask 'Should Slate handle HTTPS? Answer no if a web server already uses ports 80 and 443 [yes]: ' yes)}
    case $https in
        [Yy]*) proxy=https ;;
        [Nn]*) proxy=http ;;
        *) fail "Answer yes or no." ;;
    esac

    updates=${SLATE_AUTO_UPDATES:-$(ask 'Install new versions of Slate by itself, at night? [yes]: ' yes)}

    mkdir -p "$folder"
    cd "$folder"
    curl -fsSL "$releases/download/$version/compose.yaml" -o compose.yaml || fail "Couldn't download Slate $version."
    curl -fsSL "$releases/download/$version/slate" -o slate || fail "Couldn't download Slate $version."
    chmod 755 slate

    cat > .env <<END
# Settings of this installation. After a change, run ./slate restart.
SLATE_VERSION=$version
SLATE_DOMAIN=$domain
COMPOSE_PROFILES=$proxy,blue
# You can change the name in the admin, under Stores. This one doesn't count then.
APP_NAME="$name"
APP_ENV=production
APP_DEBUG=false
APP_URL=https://$domain
STORE_CURRENCY=$currency

# The secrets in the database can't be read without this key.
APP_KEY=base64:$(random)
DB_PASSWORD=$(random | tr -dc 'A-Za-z0-9')

# Set up email in the admin, under Email. What you save there counts instead of
# these.
MAIL_MAILER=log
SENDGRID_API_KEY=
RESEND_API_KEY=
MAIL_HOST=
MAIL_PORT=587
MAIL_USERNAME=
MAIL_PASSWORD=
MAIL_FROM_ADDRESS=hello@$domain
MAIL_FROM_NAME="$name"
END

    docker compose pull
    ./slate start
    ./slate admin-updates on || true
    case $updates in [Yy]*) ./slate updates on || true ;; esac

    # Only whoever can read this can make the first account, and not the first
    # visitor who happens to find the store.
    link=$(./slate setup:link < /dev/null) || link=

    printf '\nSlate %s is running in %s.\n\n' "$version" "$(pwd)"
    if [ -n "$link" ]; then
        cat <<END
Open this link to make your account and set up your store:

  $link

It works once, for 24 hours. For a new one, run ./slate setup:link in that folder.
END
    else
        cat <<END
To make your account, run ./slate setup:link in that folder, and open the link that it gives you.
END
    fi
    if [ "$proxy" = http ]; then
        printf '\nPoint your web server for %s at http://127.0.0.1:8000, and pass on the Host header.\n' "$domain"
    fi
}

main "$@"
