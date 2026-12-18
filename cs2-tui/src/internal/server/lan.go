package server

import (
	"net"
	"sort"
	"strconv"
	"strings"

	"lielolan/cs2tui/internal/config"
)

// Addr is een IPv4-adres van deze pc.
type Addr struct {
	IP        net.IP
	Net       *net.IPNet // adres + subnetmasker
	Interface string     // naam van de adapter, bijv. "Ethernet", "Wi-Fi"
	Virtual   bool       // waarschijnlijk een virtuele adapter of VPN
}

func (a Addr) String() string { return a.IP.String() }

// ifaceAddr is de ruwe invoer voor filterAddrs (testbaar zonder echte adapters).
type ifaceAddr struct {
	Name  string
	Flags net.Flags
	Addr  net.Addr
}

// LANAddrs geeft de bruikbare IPv4-adressen van deze pc: alleen adapters die
// aan staan, zonder loopback, link-local (169.254.x.x) en IPv6. Virtuele
// adapters (Hyper-V, WSL, VirtualBox, VMware, Docker, VPN's) staan achteraan
// met Virtual=true. Echte adapters met een privéadres staan vooraan.
func LANAddrs() ([]Addr, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var raw []ifaceAddr
	for _, ifc := range ifs {
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			raw = append(raw, ifaceAddr{Name: ifc.Name, Flags: ifc.Flags, Addr: a})
		}
	}
	return filterAddrs(raw), nil
}

var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

func filterAddrs(raw []ifaceAddr) []Addr {
	var out []Addr
	for _, r := range raw {
		if r.Flags&net.FlagUp == 0 || r.Flags&net.FlagLoopback != 0 {
			continue
		}
		ipn, ok := r.Addr.(*net.IPNet)
		if !ok {
			continue
		}
		ip4 := ipn.IP.To4()
		if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsUnspecified() || ip4.IsMulticast() {
			continue
		}
		out = append(out, Addr{
			IP:        ip4,
			Net:       &net.IPNet{IP: ip4.Mask(ipn.Mask), Mask: ipn.Mask},
			Interface: r.Name,
			Virtual:   isVirtualName(r.Name) || cgnat.Contains(ip4),
		})
	}
	rank := func(a Addr) int {
		n := 0
		if a.Virtual {
			n += 2
		}
		if !a.IP.IsPrivate() {
			n++
		}
		return n
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	return out
}

var (
	virtualContains = []string{"vethernet", "hyper-v", "wsl", "virtualbox", "vbox", "vmware", "vmnet",
		"docker", "tailscale", "zerotier", "hamachi", "radmin", "wireguard", "openvpn", "vpn",
		"tap-windows", "npcap", "bluetooth", "pseudo"}
	virtualPrefix = []string{"br-", "veth", "virbr", "tun", "tap", "wg", "zt", "lxc", "lxd", "podman", "cni"}
)

func isVirtualName(name string) bool {
	n := strings.ToLower(name)
	for _, s := range virtualContains {
		if strings.Contains(n, s) {
			return true
		}
	}
	for _, p := range virtualPrefix {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

// LANIPs geeft de adressen om aan de rest te vertellen: de echte adapters,
// of (als er geen zijn) toch de virtuele.
func LANIPs(addrs []Addr) []string {
	var real, virt []string
	for _, a := range addrs {
		if a.Virtual {
			virt = append(virt, a.String())
		} else {
			real = append(real, a.String())
		}
	}
	if len(real) > 0 {
		return real
	}
	return virt
}

// SuggestLogHost kiest het adres van deze pc voor logaddress_add_http:
//   - draait de server op deze pc (server is 127.0.0.1/localhost of een van
//     de eigen adressen), dan 127.0.0.1 (geen firewallregel nodig);
//   - anders het eigen adres in hetzelfde subnet als de server;
//   - anders het eerste LAN-adres; "" als er geen is.
func SuggestLogHost(server string, addrs []Addr) string {
	server = strings.TrimSpace(server)
	if server == "" || strings.EqualFold(server, "localhost") {
		return "127.0.0.1"
	}
	if h, _, err := net.SplitHostPort(server); err == nil {
		server = h
	}
	if ip := net.ParseIP(server); ip != nil {
		if ip.IsLoopback() {
			return "127.0.0.1"
		}
		for _, a := range addrs {
			if a.IP.Equal(ip) {
				return "127.0.0.1"
			}
		}
		for _, a := range addrs {
			if a.Net != nil && a.Net.Contains(ip) {
				return a.String()
			}
		}
	}
	if ips := LANIPs(addrs); len(ips) > 0 {
		return ips[0]
	}
	return ""
}

// SuggestLogURL geeft de URL voor logaddress_add_http: met ListenHost uit de
// ini als die is ingevuld, anders met SuggestLogHost. "" bij rol bediening.
func SuggestLogURL(cfg *config.Config, addrs []Addr) string {
	host := strings.TrimSpace(cfg.ListenHost)
	if host == "" {
		host = SuggestLogHost(cfg.Server, addrs)
	}
	return cfg.LogURL(host)
}

// NeedsToolFirewall is waar als de logstroom van een andere pc komt, dus
// als de tool niet op de host draait (PLAN §1 "Waar draait de tool?").
func NeedsToolFirewall(cfg *config.Config, addrs []Addr) bool {
	if cfg.Role != config.RoleStats {
		return false
	}
	return SuggestLogHost(cfg.Server, addrs) != "127.0.0.1"
}

// InfoLines is [I] uit de .bat: wat de host aan de rest vertelt.
func InfoLines(cfg *config.Config, ips []string) []string {
	if len(ips) == 0 {
		ips = []string{"<ip van de host>"}
	}
	port := strconv.Itoa(cfg.Port)
	lines := []string{"--- Vertel dit aan de rest ---"}
	for _, ip := range ips {
		lines = append(lines, "  Meedoen (CS2-console):  connect "+net.JoinHostPort(ip, port))
	}
	lines = append(lines, "  Bedienen met deze tool: server-IP "+ips[0]+", RCON-wachtwoord "+cfg.Password)
	return lines
}
