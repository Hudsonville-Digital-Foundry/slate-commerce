# Watching your server

**System monitor**, under **System** in the admin, shows owners how much of the server is in use and what Slate is doing in the background. It updates by itself while it is open, and there is nothing to set up.

## What it measures

Every running copy of Slate measures itself every 15 seconds and appears as its own card. One that hasn't been heard from for a minute disappears, so you see two for a moment after an [update](updating.md#updating).

| | |
| :-- | :-- |
| CPU and memory | Of the container, if you gave it a limit. Otherwise of the whole server, with Slate's part below it. |
| Disk | Of the disk that holds Slate's files. With the standard installation, the database is on it too. |
| Database | Its size and how many connections are in use. Slate can't see the CPU, memory, or disk of a database that runs on another server. |

The charts go back seven days. A gap means that Slate wasn't running. With several servers, they show the busiest one at each moment.

This works in Docker, on Kubernetes, as a systemd service, and directly on a Linux server. On a Mac or on Windows without Docker, CPU and memory stay empty.

## Background work

| Column | |
| :-- | :-- |
| Waiting | Will start by itself. That includes emails and webhooks that failed and will be tried again. |
| Running | Going on now |
| Failed | Needs a person. Select the name to see what went wrong. A failed import is counted for a day, and a connection that doesn't work until it does. A video that failed is counted while a product has it: open the product to try again. |

## When it warns you

| Warning | What to do |
| :-- | :-- |
| The disk is almost full | Remove old backups and unused Docker images, or get a bigger disk. Do this first: the database stops when the disk is full. |
| Memory is almost used up | Raise the container's limit, or get a server with more memory |
| The CPU has been busy for five minutes | Check **Background work**. A large import, sync, or video passes by itself. If it is always busy, get a faster server. |
| The database is almost out of connections | Raise `max_connections` in Postgres, or find what else uses the database |
| The first in line should have started a while ago | Look at `./slate logs`, then restart Slate. A [paused](updating.md#switching-a-restored-store-on) store doesn't warn about this. |

It warns from 90% on, and only in the admin. It doesn't send emails, and it can't warn you when Slate itself is down. Have an outside service check `/up` for that.
