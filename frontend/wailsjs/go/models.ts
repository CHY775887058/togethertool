export namespace main {
	
	export class ConnInfo {
	    remote_addr: string;
	    network: string;
	    protocol: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.remote_addr = source["remote_addr"];
	        this.network = source["network"];
	        this.protocol = source["protocol"];
	    }
	}
	export class DisconnectedPeer {
	    session_id: string;
	    device_name: string;
	    card_str: string;
	    conn_info?: ConnInfo;
	
	    static createFrom(source: any = {}) {
	        return new DisconnectedPeer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.session_id = source["session_id"];
	        this.device_name = source["device_name"];
	        this.card_str = source["card_str"];
	        this.conn_info = this.convertValues(source["conn_info"], ConnInfo);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace transfer {
	
	export class FileEntry {
	    index: number;
	    relative_path: string;
	    size: number;
	    is_dir: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FileEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.relative_path = source["relative_path"];
	        this.size = source["size"];
	        this.is_dir = source["is_dir"];
	    }
	}
	export class SharedItem {
	    id: string;
	    path: string;
	    name: string;
	    size: number;
	    is_dir: boolean;
	    file_count?: number;
	    files?: FileEntry[];
	    transfer_id?: string;
	
	    static createFrom(source: any = {}) {
	        return new SharedItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.path = source["path"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.is_dir = source["is_dir"];
	        this.file_count = source["file_count"];
	        this.files = this.convertValues(source["files"], FileEntry);
	        this.transfer_id = source["transfer_id"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

