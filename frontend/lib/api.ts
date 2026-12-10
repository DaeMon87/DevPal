export async function api(url: string, method: string, body?: object): Promise<any> {
    const r = await fetch(url, {
        method,
        headers: body ? {"Content-Type": "application/json"} : undefined,
        body: body ? JSON.stringify(body) : undefined,
    });
    const data = await r.json().catch(() => ({}));
    if (!r.ok) throw Object.assign(new Error(data.error ?? "Request failed"), {code: data.code as string | undefined});
    return data;
}

// Error codes the server attaches when the UI must ask the user something.
export const PROFILE_REQUIRED = "profile_required";
