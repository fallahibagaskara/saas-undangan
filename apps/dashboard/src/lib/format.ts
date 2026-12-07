// Format tampilan — Bahasa Indonesia, angka tabular (tidak bergeser).

export function formatIDR(n: number): string {
	return new Intl.NumberFormat('id-ID', {
		style: 'currency',
		currency: 'IDR',
		maximumFractionDigits: 0
	}).format(n);
}

export function formatDateTime(iso: string | null | undefined): string {
	if (!iso) return '—';
	const d = new Date(iso);
	if (Number.isNaN(d.getTime())) return '—';
	return new Intl.DateTimeFormat('id-ID', {
		day: 'numeric',
		month: 'short',
		year: 'numeric',
		hour: '2-digit',
		minute: '2-digit'
	}).format(d);
}

export function formatDate(iso: string | null | undefined): string {
	if (!iso) return '—';
	const d = new Date(iso);
	if (Number.isNaN(d.getTime())) return '—';
	return new Intl.DateTimeFormat('id-ID', {
		day: 'numeric',
		month: 'long',
		year: 'numeric'
	}).format(d);
}

export const ORDER_STATUS_LABEL: Record<string, string> = {
	draft: 'Draf',
	pending_payment: 'Menunggu Pembayaran',
	paid: 'Dibayar',
	fulfilled: 'Aktif',
	expired: 'Kedaluwarsa',
	cancelled: 'Dibatalkan',
	refunded: 'Dikembalikan'
};

export const ORDER_STATUS_CHIP: Record<string, string> = {
	draft: 'chip-grey',
	pending_payment: 'chip-gold',
	paid: 'chip-green',
	fulfilled: 'chip-green',
	expired: 'chip-grey',
	cancelled: 'chip-red',
	refunded: 'chip-brown'
};

export function orderStatusLabel(status: string): string {
	return ORDER_STATUS_LABEL[status] ?? status;
}

export function orderStatusChip(status: string): string {
	return ORDER_STATUS_CHIP[status] ?? 'chip-grey';
}
