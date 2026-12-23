// Opens the shell's search from inside a page; null where there is no workspace to search.
import { createContext, useContext } from 'react'

export const OpenFind = createContext<(() => void) | null>(null)

/** The shell's search, or null where there is none. */
export const useOpenFind = () => useContext(OpenFind)
