import { configure } from '@testing-library/dom'

// The default of 1 s is too short for a page's first render while the other
// test files keep every core busy.
configure({ asyncUtilTimeout: 3000 })
