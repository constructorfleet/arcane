export type IconVariant = 'emerald' | 'red' | 'amber' | 'blue' | 'purple' | 'gray' | 'sky' | 'orange';

export const iconTextClass: Record<IconVariant, string> = {
	emerald: 'text-success',
	red: 'text-destructive',
	amber: 'text-warning',
	blue: 'text-info',
	purple: 'text-purple',
	gray: 'text-muted-foreground',
	sky: 'text-sky',
	orange: 'text-orange'
};
