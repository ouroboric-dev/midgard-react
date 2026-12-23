import { logo, mark as theMark } from "@/lib/design";

export interface LogoProps {
  /** The product's or the company's name: the picture's text, and what stands in its place while there is no logo. */
  name: string;
  /** The mark, the small square form of the logo. A company with no mark shows its logo. */
  mark?: boolean;
}

/**
 * The company's logo, or its mark, in the file of the mode: the light file, and in dark mode (the reader's device, or
 * data-theme="dark" on the page) the -dark file. Place a logo with this component only: an <img> of a logo file shows
 * that one file in both modes.
 */
export function Logo({ name, mark = false }: LogoProps) {
  const files = mark && theMark.light ? theMark : logo;
  if (!files.light) return <span className="ui-wordmark">{name}</span>;
  if (!files.dark) return <img className="ui-logo" src={files.light} alt={name} />;
  return (
    <>
      <img className="ui-logo dark:hidden" src={files.light} alt={name} />
      <img className="ui-logo hidden dark:block" src={files.dark} alt={name} />
    </>
  );
}
