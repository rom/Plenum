# make            build plenum.pp
# make install    load module and relabel files (root)
all:
	./build.sh

install: all
	semodule -i plenum.pp
	restorecon -Rv /usr/local/bin/plenum /etc/plenum /var/lib/plenum || true
	semanage port -a -t plenum_port_t -p tcp 8080 2>/dev/null || semanage port -m -t plenum_port_t -p tcp 8080

uninstall:
	semanage port -d -t plenum_port_t -p tcp 8080 || true
	semodule -r plenum

clean:
	rm -rf plenum.pp tmp

.PHONY: all install uninstall clean
