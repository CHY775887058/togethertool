package network

import (
	"fmt"
	"net"
	"strings"

	"togethertool/internal/card"
)

// NetworkInfo holds the discovered network information.
type NetworkInfo struct {
	LANAddrs   []string
	PublicAddr string
	NATType    uint8
	UPnPPort   uint16
	ListenPort uint16
}

// Probe discovers network information: LAN addresses, public IP, NAT type, and UPnP mapping.
func Probe(listenPort uint16) (*NetworkInfo, error) {
	info := &NetworkInfo{
		ListenPort: listenPort,
	}

	// Enumerate LAN addresses.
	info.LANAddrs = enumerateLANAddrs()

	// STUN probe for public IP and NAT type.
	publicAddr, natType, err := STUNProbe()
	if err != nil {
		info.NATType = card.NATUnknown
	} else {
		info.PublicAddr = publicAddr
		info.NATType = natType
	}

	// Try UPnP port mapping.
	upnpPort, err := UPnPPortMapping(listenPort)
	if err == nil && upnpPort != 0 {
		info.UPnPPort = upnpPort
	}

	return info, nil
}

// enumerateLANAddrs returns non-loopback, non-link-local, non-virtual IPv4/IPv6 addresses.
// It filters out addresses from common virtual adapters (VMware, WSL, Hyper-V, etc.)
// and limits the result to at most 4 addresses (IPv4 first).
func enumerateLANAddrs() []string {
	var addrs []string

	ifaces, err := net.Interfaces()
	if err != nil {
		return addrs
	}

	for _, iface := range ifaces {
		// Skip down and loopback interfaces.
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		// 跳过常见虚拟网卡
		if isVirtualInterface(iface.Name) {
			continue
		}

		ifaceAddrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		for _, addr := range ifaceAddrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}

			if ip == nil {
				continue
			}

			// Skip loopback and link-local addresses.
			if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
				continue
			}

			// 跳过虚拟网段（VMware/WSL/Hyper-V 常用网段）
			if isVirtualSubnet(ip) {
				continue
			}

			// 只保留真正的私有/LAN 地址：
			// - IPv4: 10/8, 172.16/12, 192.168/16
			// - IPv6: ULA (fc00::/7)
			// 公网 IPv6 地址（如国内运营商分配的 2408:...）不属于 LAN 地址，
			// 即使两台设备在同一交换机上，公网 IPv6 流量可能绕行 ISP 路由。
			if !isLANAddress(ip) {
				continue
			}

			addrs = append(addrs, ip.String())
		}
	}

	// 优先保留 IPv4，最多 4 个地址
	var ipv4, ipv6 []string
	for _, a := range addrs {
		if strings.Contains(a, ":") {
			ipv6 = append(ipv6, a)
		} else {
			ipv4 = append(ipv4, a)
		}
	}
	result := ipv4
	result = append(result, ipv6...)
	if len(result) > 4 {
		result = result[:4]
	}
	return result
}

// isLANAddress checks if an IP address is a true private/LAN address.
// IPv4: 10/8, 172.16/12, 192.168/16
// IPv6: ULA fc00::/7
// Public IPv6 addresses (e.g., 2408:... assigned by Chinese ISPs) are NOT LAN addresses.
func isLANAddress(ip net.IP) bool {
	if ip4 := ip.To4(); ip4 != nil {
		return ip4[0] == 10 ||
			(ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31) ||
			(ip4[0] == 192 && ip4[1] == 168)
	}
	// IPv6 ULA fc00::/7
	if len(ip) == 16 && (ip[0]&0xfe) == 0xfc {
		return true
	}
	return false
}

// isVirtualInterface 根据网卡名称判断是否为虚拟网卡
func isVirtualInterface(name string) bool {
	nameLower := strings.ToLower(name)
	virtualPrefixes := []string{
		"vmware",   // VMware 虚拟网卡
		"vnic",     // VMware 虚拟网卡
		"vmnet",    // VMware 网络适配器
		"veth",     // 虚拟以太网 / Docker 虚拟网卡
		"docker",   // Docker 网桥
		"br-",      // Docker 自定义网桥
		"vbox",     // VirtualBox
		"tun",      // VPN 隧道
		"tap",      // 虚拟以太网隧道
		"wg",       // WireGuard
		"utun",     // macOS VPN
		"awdl",     // macOS AWDL
		"bridge",   // 网桥
		"vEthernet", // Hyper-V 虚拟交换机
		"hyper-v",  // Hyper-V
		"ws",       // WSL (Windows)
		"loopback", // 回环
		"bluetooth", // 蓝牙
		"pan",      // 蓝牙个人区域网
	}
	for _, prefix := range virtualPrefixes {
		if strings.Contains(nameLower, prefix) {
			return true
		}
	}
	return false
}

// isVirtualSubnet 判断 IP 是否属于虚拟网段
func isVirtualSubnet(ip net.IP) bool {
	// VMware 常用网段: 172.16.0.0/12 中的 172.16.x.x ~ 172.31.x.x
	// WSL 常用网段: 172.16.0.0/12 中的 172.x.x.x
	// 但 172.16-31.x.x 也可能是企业内网，所以只过滤已知的虚拟网段
	//
	// 常见虚拟网段:
	//   VMware: 192.168.x.x (但这也可能是真实局域网，不过滤)
	//   WSL2:   172.x.x.x/20 (动态分配)
	//   Hyper-V: 172.x.x.x/20
	//
	// 由于 172.16-31 和 192.168 也可能是真实局域网，
	// 这里只过滤 100.64.0.0/10 (CGNAT 保留地址，不会是局域网地址)

	if ip.To4() == nil {
		return false
	}

	// CGNAT 保留地址 100.64.0.0/10 — 不是局域网地址
	cgnat := net.IPNet{
		IP:   net.ParseIP("100.64.0.0"),
		Mask: net.CIDRMask(10, 32),
	}
	if cgnat.Contains(ip) {
		return true
	}

	return false
}

// FormatPublicAddr returns the public address with port for use in ConnectionCard.
func FormatPublicAddr(ip string, port uint16) string {
	// Handle IPv6 addresses.
	if strings.Contains(ip, ":") {
		return fmt.Sprintf("[%s]:%d", ip, port)
	}
	return fmt.Sprintf("%s:%d", ip, port)
}
