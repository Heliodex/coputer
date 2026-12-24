import { spawn } from "node:child_process"

export function format(tool: string, content: string): Promise<string> {
	return new Promise((resolve, reject) => {
		// Without arguments, the formatter reads from stdin and writes to stdout
		const proc = spawn(tool)
		const out: Buffer[] = []
		const err: Buffer[] = []

		proc.stdout.on("data", (data: Buffer) => out.push(data))
		proc.stderr.on("data", (data: Buffer) => err.push(data))

		// The tool couldn't be started
		proc.on("error", reject)
		// The tool stopped before reading everything, its exit code says why
		proc.stdin.on("error", () => {})

		proc.on("close", (code, signal) => {
			if (code === 0) {
				resolve(Buffer.concat(out).toString())
				return
			}

			const message = Buffer.concat(err).toString().trim()
			reject(
				new Error(
					message ||
						`Formatter exited with ${signal ?? `code ${code}`}`
				)
			)
		})

		proc.stdin.end(content)
	})
}
