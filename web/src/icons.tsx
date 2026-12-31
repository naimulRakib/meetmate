import type { ComponentChildren } from "preact";

// One set: 24px grid, 1.75 stroke, round caps.
function Icon({ children }: { children: ComponentChildren }) {
  return (
    <svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
      stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">
      {children}
    </svg>
  );
}

export const SettingsIcon = () => (
  <Icon><path d="M4 7h9M17 7h3M4 17h3M11 17h9" /><circle cx="15" cy="7" r="2" /><circle cx="9" cy="17" r="2" /></Icon>
);
export const BackIcon = () => <Icon><path d="M19 12H5M11 6l-6 6 6 6" /></Icon>;
export const SendIcon = () => <Icon><path d="M12 19V5M6 11l6-6 6 6" /></Icon>;
export const NextIcon = () => <Icon><path d="M6 6l8 6-8 6zM18 6v12" /></Icon>;
export const CheckIcon = () => <Icon><path d="M5 12.500l4.500 4.500L19 7.500" /></Icon>;
export const SeenIcon = () => <Icon><path d="M2.500 12.500L7 17l9-9.500M12.500 15.500L14 17l8-9.500" /></Icon>;
export const SmileIcon = () => <Icon><circle cx="12" cy="12" r="8.500" /><path d="M8.500 14c.800 1.300 2 2 3.500 2s2.700-.700 3.500-2M9 9.500v.500M15 9.500v.500" /></Icon>;
export const CloseIcon = () => <Icon><path d="M6 6l12 12M18 6L6 18" /></Icon>;
export const ClockIcon = () => <Icon><circle cx="12" cy="12" r="8.500" /><path d="M12 7.500V12l3 2" /></Icon>;
export const ShieldIcon = () => <Icon><path d="M12 3l7 3v5c0 5-3 8.500-7 10-4-1.500-7-5-7-10V6z" /></Icon>;
export const PhoneIcon = () => <Icon><path d="M5 4h4l2 5-2.500 1.500a11 11 0 005 5L15 13l5 2v4a2 2 0 01-2 2A16 16 0 013 6a2 2 0 012-2z" /></Icon>;
export const ShareIcon = () => <Icon><path d="M12 15V4M8 7.500L12 3.500l4 4M5 12v6.500a1.500 1.500 0 001.500 1.500h11a1.500 1.500 0 001.500-1.500V12" /></Icon>;
export const ChevronIcon = () => <Icon><path d="M9 6l6 6-6 6" /></Icon>;
