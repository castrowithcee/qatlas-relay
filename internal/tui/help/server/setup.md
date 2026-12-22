---
title: Setting up the server
order: 2
keywords: [setup, domain, reverse proxy, Caddy, Traefik, port 443, certificate]
screens: [dialog/setup.domain, dialog/setup.way, dialog/setup.plan]
---
Up to three questions lead to a server. {back} ends the setup at each of them, and nothing has changed.

# The domain

Clients reach the server at this name, so it has to lead to this machine already.

# RHEL 9 and 10

If SELinux keeps the reverse proxy from reaching the relay, the plan turns on one SELinux switch. It goes off again when the server is removed or takes port 443, if the setup turned it on. If firewalld closes port 80 or 443, you learn how to open it; the firewall stays as it is.

# Who serves port 443

You are asked this if no reverse proxy runs here, or if you change a server that is set up.

- **use the reverse proxy:** the proxy that runs here keeps the port and gets a route to the relay.
- **install Caddy**, **install Traefik:** installs the proxy from its vendor, on Debian, Ubuntu, and RHEL 9 and 10 with related systems. Under RHEL with SELinux enforcing, the package of Caddy turns the switch on for good. Other services can use it as well, and it stays when the relay is removed. The system does not update Traefik, so you do.
- **port 443 for the relay:** the relay takes the port itself and gets its certificate from Let's Encrypt. No other service can use the port then.

A proxy that loses the port is stopped. Every other site behind it goes offline.

# The plan

You see every file and service that would change. Scroll with {page.up} and {page.down}.

- **set up server:** makes the changes and starts the server. If one runs already, clients notice a short interruption.
- **cancel:** leaves the machine as it is.
