# Academy attacker box: a lean Kali with the tools needed by the labs.
# Build: docker build -t academy/attacker:latest content/images/attacker
# Optional heavy extras (Metasploit, ~1.5 GB): --build-arg FULL=1
#
# kali-last-release follows the quarterly Kali releases: its packages change four times a year
# instead of every day, so what works today keeps working.
FROM kalilinux/kali-last-release

ARG FULL=0
ENV LANG=C.UTF-8 TERM=xterm-256color
COPY install-tools.sh /usr/local/sbin/

RUN install-tools.sh \
      # shell & editing
      bash-completion tmux vim nano less file jq tree man-db procps psmisc ca-certificates \
      # networking
      iproute2 iputils-ping net-tools dnsutils whois traceroute netcat-traditional socat \
      tcpdump tshark curl wget openssh-client ftp telnet smbclient ldap-utils snmp rsync \
      # recon & web
      nmap masscan gobuster ffuf dirb nikto whatweb sqlmap wfuzz \
      # credentials
      hydra john hashcat-utils wordlists \
      # AD / Windows protocols
      python3-impacket impacket-scripts netexec enum4linux-ng \
      # exploitation & dev
      python3 python3-pip python3-requests python3-pwntools gdb gcc make git exploitdb \
 && if [ "$FULL" = "1" ]; then install-tools.sh metasploit-framework; fi \
 && (gunzip /usr/share/wordlists/rockyou.txt.gz 2>/dev/null || true)

# later additions, in a layer of their own: adding a tool does not download everything again
RUN install-tools.sh krb5-user bloodyad gpp-decrypt sshpass proxychains4
RUN install-tools.sh xxd libimage-exiftool-perl

# Kali marks nmap with rights this box does not have (cap_net_admin), and Linux refuses to start a
# program that asks for them. Root needs no mark to scan.
RUN getcap -r /usr 2>/dev/null | cut -d' ' -f1 | xargs -r -n1 setcap -r

COPY tmux.conf /etc/tmux.conf
COPY bashrc /etc/academy.bashrc
COPY motd /etc/motd
RUN echo 'source /etc/academy.bashrc' >> /etc/bash.bashrc

RUN touch /root/.hushlogin
WORKDIR /root
CMD ["sleep", "infinity"]
